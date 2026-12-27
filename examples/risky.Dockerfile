FROM python:latest
ENV API_KEY=abc123
COPY . .
RUN pip install -r requirements.txt
RUN curl -s https://example.com/setup.sh | bash
CMD python app.py
